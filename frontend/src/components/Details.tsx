import {createEffect, createSignal, Show, type Element} from 'solid-js';
import {LIVE, catalog, deptName, DIMS, semesterName, type Course} from '../catalog';
import {detail, detailCourse, setDetail} from '../dialogs';
import {clock, say} from '../periods';
import {inPlan, plan, rankOf, toggle, toggleWish} from '../plan';
import {resetFilters} from '../search';
import {call, grades, hour, setGrades, setToken, token, type Grades} from '../server';
import {setView} from '../storage';
import {CommentBox} from './Comment';
import {Star} from './Star';
import {conflict, Lines, Modal, Syllabus} from './parts';
import {Week} from './Week';

const SCORES = ['A+', 'A', 'A-', 'B+', 'B', 'B-', 'C+', 'C', 'C-', 'D', 'E', 'X'];

function Score(props: {grades: Grades}) {
  const spread = () => SCORES.filter(s => props.grades.distribution?.[s]).map(s => `${s}\u00a0${props.grades.distribution![s]}`).join('、');
  return <><b>{`平均 GPA ${props.grades.gpa.toFixed(2)}`}</b>{`，${props.grades.students} 人`}<p>{spread()}</p>
    <p>{`${semesterName(props.grades.semester)}${props.grades.teacher || '教師未定'}${props.grades.sameTeacher ? '' : '（不是這學期的老師）'}，資料來自 `}<a href={`https://myntust.com/courses/${encodeURIComponent(props.grades.code)}`} target="_blank" rel="noopener">myNTUST</a></p></>;
}

/** Takes the user's own token for myNTUST. The server keeps it. */
function TokenForm(props: {refused: boolean}) {
  let box!: HTMLInputElement;
  const save = async (e: SubmitEvent) => {
    e.preventDefault();
    const {ok} = await call('grades/token', 'PUT', {token: box.value.trim()}).catch(() => ({ok: false}));
    if (ok) return setToken(n => n + 1);
    box.setCustomValidity('這不像是 API Token，請重新複製');
    box.reportValidity();
  };
  createEffect(() => {}, () => box.focus());
  return <><p>{props.refused ? 'myNTUST 不接受目前的 Token。' : ''}到 <a href="https://myntust.com/api/management" target="_blank" rel="noopener">myNTUST</a> 申請 API Token（要先驗證信箱和學號），再貼到這裡。Token 只存在這台電腦，查詢成績時才會傳給 myNTUST。</p>
    <form id="tokenform" onSubmit={save}><input ref={box} type="password" autocomplete="off" required aria-label="myNTUST API Token" placeholder="API Token" onInput={() => box.setCustomValidity('')} /><button class="line">儲存</button></form></>;
}

/** Past grades come from myNTUST, where students share them. The server asks its API with the user's own token, one course
    at a time and only when its details are open. They may be from another section or teacher, so this says whose. */
function Past(props: {code: string}) {
  const [state, setState] = createSignal<'' | 'form' | 'refused' | {text: string}>('');
  async function ask(code: string, signal: AbortSignal) {
    try {
      const {ok, status, data} = await call<{grades: Grades | null}>(`grades/${code}`, 'POST', undefined, signal);
      if (signal.aborted) return;
      if (ok) setGrades(g => { g[code] = data.grades; });
      else if (status === 409) setState('refused');
      else setState({text: data.until ? `${hour(data.until)} 後可以再查` : '現在查不到，請稍後再試'});
    } catch (e) {
      if (signal.aborted) return;
      console.warn(e);
      setState({text: '現在查不到，請稍後再試'});
    }
  }
  createEffect(() => ({code: props.code, any: token() > 0 || grades[props.code] !== undefined, token: token()}), ({code, any}) => {
    if (!any) return;
    const stop = new AbortController();
    setState('');
    ask(code, stop.signal);
    return () => stop.abort();
  });
  const failed = () => { const s = state(); return typeof s === 'object' ? s.text : ''; };
  return <Show when={grades[props.code] === undefined} fallback={<Show when={grades[props.code]} fallback="myNTUST 沒有這門課的成績">{g => <Score grades={g()} />}</Show>}>
    <Show when={state() !== 'form' && state() !== 'refused'} fallback={<TokenForm refused={state() === 'refused'} />}>
      <Show when={token()} fallback={<button type="button" class="link" data-act="token" onClick={() => setState('form')}>設定 myNTUST Token 來查詢</button>}>{failed() || '查詢中…'}</Show>
    </Show>
  </Show>;
}

function Info(props: {course: Course}) {
  const c = () => props.course, code = () => props.course.code, trouble = () => conflict(props.course);
  const others = () => catalog().courses.filter(o => o.name === c().name).length - 1;
  const limit = (n?: number) => n == null ? '不限' : ` ${n} 人`;
  const showOthers = () => {
    const q = c().name;
    setDetail('');
    setView('find');
    resetFilters({q, level: ''});
    document.getElementById('find')!.scrollTop = 0;
  };
  const added = () => inPlan(code()), full = () => c().left <= 0;
  const Fact = (p: {name: string; when?: unknown; children: Element}) => <Show when={p.when === undefined || p.when}><div><dt>{p.name}</dt><dd>{p.children}</dd></div></Show>;
  const Figure = (p: {of: string | number; unit: string; more: string; class?: Record<string, boolean>}) => <p class={p.class}><b>{p.of}</b>{p.unit}<span>{p.more}</span></p>;
  return <div id="info">
    <div class="band bar">
      <span class="code">{code()}</span>
      <button type="button" class={added() ? 'line' : 'solid'} autofocus data-act="toggle" data-code={code()} onClick={() => toggle(code())}>{added() ? '從課表移除' : '加入課表'}</button>
      <Star code={code()} />
    </div>
    <div class="band">
      <h3 id="dname">{c().name}</h3>
      <p class="meta">{`${c().teacher || '教師未定'}　${deptName(c().dept)}`}</p>
      <Show when={trouble()}>{t => <p class={t().class}>{t().text}</p>}</Show>
      <div class="figures num">
        <Figure of={c().credit} unit="學分" more={`${c().req ?? ''}修，${c().term === '全' ? '全學年' : '半學年'}`} />
        <Show when={c().cap != null} fallback={<Figure of={c().enrolled} unit="人已選" more="不限人數" />}>
          <Figure of={Math.max(0, c().left)} unit={full() ? '已滿' : '剩餘名額'} more={`${c().enrolled} / ${c().cap}`} class={{full: full()}} /></Show>
        <Show when={c().dim}>{dim => <Figure of={dim()} unit="向度" more={DIMS[dim()] || ''} />}</Show>
      </div>
    </div>
    <dl class="num">
      <Fact name="時間"><Show when={c().runs.length} fallback="未定">
        <div class="time" tabindex="0" onFocus={e => e.currentTarget.querySelector('.map')!.scrollIntoView({block: 'nearest'})}><span><Lines of={c().runs.map(r => `${say(r)} 節，${clock(r)}`)} /></span>
          <div class="map"><Week course={c()} warn={trouble()?.class === 'warn'} /></div></div></Show></Fact>
      <Fact name="教室" when={c().room.length}>{c().room.join('、')}</Fact>
      <Fact name="留言"><CommentBox code={code()} /></Fact>
      <Fact name="備註" when={c().note.length}><Lines of={c().note} /></Fact>
      <Fact name="過去成績" when={LIVE}><div id="past"><Past code={code()} /></div></Fact>
    </dl>
    <dl class="num small">
      <Fact name="選課人數">{`${c().enrolled} 人，其中境外生 ${c().foreign ?? 0} 人`}</Fact>
      <Fact name="人數上限">{`加退選${limit(c().cap)}，初選${limit(c().cap0)}`}</Fact>
      <Fact name="每週時數">{`上課 ${c().lecture ?? 0}，實習 ${c().lab ?? 0}`}</Fact>
      <Fact name="校際名額" when={!!(c().ntu || c().ntnu)}>{`臺大 ${c().ntu ?? 0}，臺師大 ${c().ntnu ?? 0}`}</Fact>
    </dl>
    <div class="foot">
      <Syllabus course={c()} />
      <Show when={added() && !plan().must.includes(code())}><button type="button" class="link" data-act="wish" data-code={code()} onClick={() => toggleWish(code())}>{rankOf(code()) ? '移出志願序' : '排入志願'}</button></Show>
      <Show when={others()}><button type="button" class="link" data-act="same" data-code={code()} onClick={showOthers}>{`看同名的其他 ${others()} 班`}</button></Show>
      <button type="button" class="link" data-act="close" onClick={() => setDetail('')}>關閉</button>
    </div>
  </div>;
}

export function Details() {
  return <Modal id="dlg" labelledby="dname" code={detail()} open={!!detailCourse()} onClose={() => setDetail('')}>
    <Show when={detailCourse()}>{c => <Info course={c()} />}</Show>
  </Modal>;
}
