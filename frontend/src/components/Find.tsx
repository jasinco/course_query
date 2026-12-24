import {createEffect, createMemo, For, Show} from 'solid-js';
import {LIVE, asOf, catalog, deptName, DIMS, fmt, semesterName, type Course} from '../catalog';
import {setDetail} from '../dialogs';
import {sayAll} from '../periods';
import {inPlan, rankOf, toggle} from '../plan';
import {activeClass, anyFilter, classKey, elsewhere, filters, free, hits, narrow, otherLevel, pickLevel, pickYear, resetFilters, setPointed, showMore, shown} from '../search';
import {asking, className, grades, hour, pull, pulling} from '../server';
import {conflict, Syllabus} from './parts';
import {Week} from './Week';

function Check(props: {id?: string; tag?: string; text: string; title?: string; hidden?: boolean; disabled?: boolean; on: boolean; onChange: (on: boolean) => void}) {
  return <label class="chip" title={props.title} hidden={props.hidden} id={props.id === 'own' ? 'ownchip' : undefined}>
    <input type="checkbox" id={props.id} data-tag={props.tag} disabled={props.disabled} checked={props.on} onInput={e => props.onChange(e.currentTarget.checked)} />{props.text}</label>;
}

function Pick(props: {id: string; label: string; hidden?: boolean; value: string; options: [value: string, text: string][]; onPick: (value: string) => void}) {
  return <select id={props.id} aria-label={props.label} hidden={props.hidden} onInput={e => props.onPick(e.currentTarget.value)}>
    <For each={props.options} keyed={o => o[0]}>{o => <option value={o()[0]} selected={o()[0] === props.value}>{o()[1]}</option>}</For>
  </select>;
}

function Filters() {
  let box!: HTMLInputElement;
  // Not bound with value=, so that nothing is written into the box while someone is still composing Chinese text in it.
  createEffect(() => filters.q, q => { if (box.value !== q) box.value = q; });
  const count = (key: 'dept' | 'dim', v: string) => catalog().courses.filter(c => c[key] === v).length;
  const depts = createMemo(() => Object.entries(catalog().depts).map(([d, name]): [string, string] => [d, `${d} ${name}（${count('dept', d)}）`]));
  const dims = createMemo(() => [...new Set(catalog().courses.map(c => c.dim ?? '').filter(Boolean))].sort().map((d): [string, string] => [d, `${d} ${DIMS[d] || ''}（${count('dim', d)}）`]));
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

  return <form id="filters" role="search" onSubmit={e => e.preventDefault()}>
    <input ref={box} id="q" type="search" autocomplete="off" spellcheck={false} aria-label="搜尋課程" placeholder="課名、老師、課號或備註" onInput={e => narrow({q: e.currentTarget.value})} />
    <div class="selects">
      <Pick id="level" label="學制" hidden={!catalog().courses.some(c => c.level === 'gr')} value={filters.level} onPick={pickLevel} options={[['ug', '大學部'], ['gr', '研究所'], ['', '大學部與研究所']]} />
      <Pick id="dept" label="開課單位" value={filters.dept} onPick={dept => narrow({dept})} options={[['', '所有單位'], ...depts()]} />
      <Pick id="year" label="年級" hidden={!LIVE} value={filters.year} onPick={pickYear} options={[['', '年級不限'], ['1', '一年級'], ['2', '二年級'], ['3', '三年級'], ['4', '四年級']]} />
      <Pick id="dim" label="通識向度" value={filters.dim} onPick={dim => narrow({dim})} options={[['', '向度不限'], ['*', '所有通識向度'], ...dims()]} />
      <Pick id="req" label="必選修" value={filters.req} onPick={req => narrow({req})} options={[['', '必修與選修'], ['必', '必修'], ['選', '選修']]} />
    </div>
    <div id="classbar"><p id="classnote" role="status">{note()}</p>
      <Check id="own" title="不列出國文、英文等其他單位開的課" hidden={!activeClass()} text="只看本系開的課" on={filters.own} onChange={own => narrow({own})} /></div>
    <div class="chips" id="chips">
      <Check id="seats" text="還有名額" on={filters.seats} onChange={seats => narrow({seats})} />
      <Check id="fit" text="不與課表衝堂" disabled={free()} on={filters.fit} onChange={fit => narrow({fit})} />
      <Check id="open" title="隱藏備註為「遴選不開放選修」或「不開放電腦選課」的課" text="隱藏不開放自選" on={filters.open} onChange={open => narrow({open})} />
      <For each={catalog().tags}>{(tag, i) => <Check id={`tag${i()}`} tag={tag} text={tag} on={filters.tags.includes(tag)} onChange={on => pickTag(tag, on)} />}</For>
    </div>
    <div id="slotbar" hidden={!filters.slots.length}>
      <p>時段 <b id="slottext">{sayAll(filters.slots)}</b></p>
      <Check id="within" text="整門課都在時段內" on={filters.within} onChange={within => narrow({within})} />
      <button type="button" class="link" data-act="slots" onClick={() => narrow({slots: []})}>清除時段</button>
    </div>
  </form>;
}

function Seats(props: {course: Course}) {
  const full = () => props.course.left <= 0;
  return <Show when={props.course.cap != null} fallback={<div class="seat num"><strong>{`${props.course.enrolled} 人`}</strong>不限人數</div>}>
    <div class={['seat', 'num', {full: full()}]}><strong>{full() ? '已滿' : `剩 ${props.course.left}`}</strong>{`${props.course.enrolled} / ${props.course.cap}`}</div>
  </Show>;
}

/** The list shows a past GPA only if the same teacher gave it. */
const gpa = (code: string) => { const g = grades[code]; return g?.sameTeacher ? `　GPA ${g.gpa.toFixed(2)}` : ''; };

function Row(props: {course: Course}) {
  const code = () => props.course.code, on = () => inPlan(code());
  const trouble = createMemo(() => free() ? null : conflict(props.course));
  const tags = () => [...(rankOf(code()) ? [`志願 ${rankOf(code())}`] : []), ...(props.course.closed ? ['不開放自選'] : []), ...props.course.tags];
  return <li data-code={code()} onPointerOver={() => setPointed(code())} onFocusIn={() => setPointed(code())}>
    <Week course={props.course} warn={trouble()?.class === 'warn'} />
    <div>
      <button type="button" class="open" data-act="info" data-code={code()} onClick={() => setDetail(code())}><b>{props.course.name}</b>{' '}
        <span class="meta">{`${code()}　${props.course.teacher || '教師未定'}　${deptName(props.course.dept)}`}</span></button>{' '}
      <span class="when num">{props.course.when}</span>{' '}
      <span class="meta" style={{display: 'inline'}}>{`　${props.course.credit} 學分　${props.course.req ?? ''}修${props.course.dim ? `　${props.course.dim} 向度` : ''}`}<span data-gpa={code()}>{gpa(code())}</span></span>
      <Show when={trouble()}>{t => <div class={t().class}>{t().text}</div>}</Show>
      <Show when={tags().length}><div><For each={tags()}>{tag => <span class="tag">{tag}</span>}</For></div></Show>
    </div>
    <Seats course={props.course} />
    <Syllabus course={props.course} text="大綱" class="sy" />
    <button type="button" class="add" data-act="toggle" data-code={code()} aria-pressed={on() ? 'true' : 'false'} aria-label={`${on() ? '從課表移除' : '加入課表'} ${props.course.name}`} onClick={() => toggle(code())}>
      <svg viewBox="0 0 18 18" aria-hidden="true"><path d={on() ? 'M3 9.5l4 4 8-9' : 'M9 2v14M2 9h14'} /></svg></button>
  </li>;
}

export function Find() {
  const rest = () => hits().length - shown();
  return <main id="find">
    <header id="top">
      <h1>臺科大課程查詢</h1>
      <p id="src">{`${semesterName(catalog().semester)}人數為 ${asOf()} 的資料。非官方工具，選課前請以學校系統為準。`}</p>
      <button type="button" class="link" id="pull" data-act="pull" hidden={!LIVE} disabled={pulling()} onClick={() => pull()}>{pulling() ? '更新中…' : '更新資料'}</button>
    </header>
    <Filters />
    <div id="head">
      <h2 id="count" class="num" aria-live="polite">{`${fmt(hits().length)} 門課`}</h2>
      <button type="button" class="link" id="reset" data-act="reset" hidden={!anyFilter()} onClick={() => resetFilters()}>清除條件</button>
      <Pick id="sort" label="排序" value={filters.sort} onPick={sort => narrow({sort})} options={[['', '預設排序'], ['left', '剩餘名額多的在前'], ['hot', '選課人數多的在前'], ['time', '上課時間早的在前'], ['credit', '學分多的在前']]} />
    </div>
    <ul id="list" onPointerLeave={() => setPointed('')} onFocusOut={() => setPointed('')}>
      <For each={hits().slice(0, shown())} keyed={c => c.code}>{c => <Row course={c()} />}</For>
    </ul>
    <button type="button" class="link" id="more" data-act="more" hidden={rest() <= 0} onClick={showMore}>{`顯示更多（還有 ${fmt(Math.max(0, rest()))} 門）`}</button>
    <div id="none" hidden={hits().length > 0}><p>沒有符合的課。試著減少關鍵字，或清除條件。</p>
      <button type="button" class="link" id="wider" data-act="wider" hidden={!elsewhere()} onClick={() => narrow({level: otherLevel()})}>{`看${filters.level === 'ug' ? '研究所' : '大學部'}的 ${fmt(elsewhere())} 門`}</button></div>
  </main>;
}
