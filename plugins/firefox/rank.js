/* Adds a button to 初選登記選課 that brings 登記志願清單 into the order copied in course-query.

   It runs as a part of the school's page (world: MAIN) and only uses what the page has for this: the step that follows when a
   dragged row is let go, and the box for a course code. So it sends nothing that the student could not send by hand, and
   nothing to anyone else. Nothing is sent before the student has seen the list and agreed, and no course is ever taken off it. */
{
  const CODE = /^[0-9A-Z]{2}[0-9G][0-9A-Z]{4}[0-9]{2}$/, HEAD = /^\s*臺科大志願序(?: (\d{3}[12H]))?\s*\n/;
  /** The school takes this many. */
  const MOST = 20;
  /** Between one course and the next, because the school's system is slow and shared. */
  const PAUSE = 3000;
  /** The page loads again after every step, so what is left to do is kept in this tab, for this long. */
  const KEY = 'course-query-ranking', FRESH = 60e3;
  const BROKEN = '看不懂這一頁的志願清單，所以沒有更動。學校的頁面可能改版了，或現在不能調整順序';

  const body = () => document.getElementById('cartTable')?.tBodies[0];
  const rows = () => [...body()?.rows ?? []].map(row => {
    const cells = [...row.cells].map(c => c.textContent.trim()), at = cells.findIndex(c => CODE.test(c));
    return {row, code: cells[at] ?? '', name: cells[at + 1] ?? ''};
  }).filter(r => r.code);
  const same = (a, b) => a.length === b.length && a.every((x, i) => x === b[i]);
  /** The page's own step after a row was dragged. It numbers the rows and saves them. Throws if the page has none. */
  const saver = () => {
    const step = window.jQuery(body()).sortable('option', 'update');
    if (typeof step !== 'function' || rows().length !== body().rows.length) throw new Error('no ranking');
    return step;
  };
  const semester = () => [...document.querySelectorAll('a[href*="/ChooseList/"]')].map(a => /[(（](\d{3}[12H])[)）]/.exec(a.textContent)?.[1]).find(Boolean);

  /* ---- what is still to be done ---- */
  const keep = job => sessionStorage.setItem(KEY, JSON.stringify({...job, at: Date.now()}));
  const drop = () => sessionStorage.removeItem(KEY);
  const kept = () => { try { return JSON.parse(sessionStorage.getItem(KEY)); } catch { return null; } };

  /** What the list means for this page: the courses that are there, those that are not, and those that only the school has. */
  function compare(list) {
    const now = rows(), was = new Map(now.map((r, i) => [r.code, i + 1])), missing = list.filter(c => !was.has(c.code));
    const room = Math.max(0, MOST - now.length);
    return {now, was, add: missing.slice(0, room), over: missing.slice(room), extra: now.filter(r => !list.some(c => c.code === r.code))};
  }
  const target = list => { const {was, extra} = compare(list); return [...list.filter(c => was.has(c.code)), ...extra].map(c => c.code); };

  function sort(job) {
    const order = target(job.list);
    if (same(order, rows().map(r => r.code))) return finish(job);
    let step;
    try { step = saver(); } catch { drop(); return tell(BROKEN); }
    const at = new Map(rows().map(r => [r.code, r.row]));
    body().append(...order.map(code => at.get(code)));
    keep({...job, stage: 'check', order});
    // If it fails, the page says so and loads itself again. Either way the list that the school then shows is what counts.
    window.jQuery(document).one('ajaxSuccess', () => { location.href = 'A02'; });
    step.call(body(), null, {item: window.jQuery(body().rows[0])});
  }

  function finish(job) {
    drop();
    if (job.refused.length) return result(job);
    tell(job.order || job.added ? `已排好 ${rows().length} 個志願，學校也存好了` : '順序已經一樣，不用更動');
  }

  let waiting;
  function addNext(job) {
    const [trying, ...todo] = job.todo, step = job.total - todo.length;
    if (!trying) return sort(job);
    const box = document.querySelector('input[name="CourseText"]'), press = document.getElementById('SingleAdd');
    if (!box || !press) { drop(); return tell(BROKEN); }
    tell(`加入中 ${step}/${job.total}：${trying.name || trying.code}（按這裡停止）`, () => { clearTimeout(waiting); drop(); tell('已停止。先前加入的課還在清單裡，順序還沒有改'); });
    waiting = setTimeout(() => {
      tell(`加入中 ${step}/${job.total}：${trying.name || trying.code}`, () => {});
      keep({...job, todo, trying});
      box.value = trying.code;
      press.click();
    }, step === 1 ? 0 : PAUSE);
  }

  /** Goes on after the page has loaded again. */
  function resume(job) {
    if (Date.now() - job.at > FRESH) { drop(); return preview(job.list, '上次沒有做完，請再確認一次。'); }
    if (job.stage === 'check') {
      if (same(job.order, rows().map(r => r.code))) return finish(job);
      drop();
      return preview(job.list, '學校存下的順序和剛才送出的不同，請再確認一次。');
    }
    const {trying} = job, there = rows().some(r => r.code === trying.code);
    addNext({...job, trying: undefined, added: job.added + there,
      refused: there ? job.refused : [...job.refused, {...trying, why: document.getElementById('alertMessage')?.dataset.message ?? ''}]});
  }

  /* ---- what the student sees ---- */
  const host = document.createElement('div'), root = host.attachShadow({mode: 'open'});
  root.innerHTML = `<style>
    :host{all:initial}
    *{box-sizing:border-box;margin:0;padding:0}
    button,dialog,textarea{font:16px/1.5 "PingFang TC","Microsoft JhengHei","Noto Sans TC","Noto Sans CJK TC",sans-serif}
    button{cursor:pointer;border-radius:8px}
    #go{position:fixed;right:20px;bottom:76px;z-index:2000;max-width:calc(100vw - 40px);padding:10px 18px;border:2px solid #fff;background:#26348b;color:#fff;font-weight:700;line-height:1.4;box-shadow:0 2px 10px rgba(0,0,0,.35)}
    dialog{width:min(520px,calc(100vw - 24px));max-height:calc(100vh - 32px);margin:auto;padding:0;border:0;border-radius:12px;background:#fff;color:#1b1f33;box-shadow:0 20px 60px rgba(0,0,0,.4);overflow-y:auto}
    dialog::backdrop{background:rgba(15,20,45,.55)}
    header{padding:22px 24px 14px}h2{font-size:22px;line-height:1.3}h2:focus{outline:0}
    p{color:#4c526b;font-size:15px}header p{margin-top:4px}
    .note{margin:0 24px 12px;padding:10px 14px;border-radius:8px;background:#fdf0d5;color:#5a3d00}
    ol{list-style:none;margin:0 24px;border-top:1px solid #d9dce8}
    li{display:grid;grid-template-columns:32px minmax(0,1fr) auto;gap:12px;align-items:center;padding:8px 0;border-bottom:1px solid #d9dce8}
    li i{display:grid;place-items:center;height:32px;border-radius:6px;background:#26348b;color:#fff;font-style:normal;font-weight:700}
    li b{display:block;font-size:16px;line-height:1.35;overflow-wrap:anywhere}li small{font-size:13px;color:#4c526b}
    li span{font-size:14px;color:#4c526b;text-align:right}
    li.move span{color:#26348b;font-weight:700}
    li.new i,li.out i{background:none;box-shadow:inset 0 0 0 2px currentColor;color:#a5380b}li.new span,li.out span{color:#a5380b;font-weight:700}li.out span{max-width:200px}
    footer{position:sticky;bottom:0;padding:14px 24px 20px;background:#fff}
    footer p{margin-bottom:12px;font-size:14px}
    .acts{display:flex;flex-wrap:wrap;gap:10px}
    .acts button{min-height:44px;padding:0 18px;border:0;background:#e8eaf3;color:#1b1f33;font-weight:700}.acts button:hover{background:#d9dcec}
    .acts .main{background:#26348b;color:#fff}.acts .main:hover{background:#1b2669}
    button:focus-visible,textarea:focus-visible{outline:3px solid #f0a020;outline-offset:2px}
    textarea{display:block;width:calc(100% - 48px);height:120px;margin:0 24px;padding:10px 12px;border:1px solid #8a90a8;border-radius:8px;resize:none}
  </style><button id="go" type="button"></button><dialog aria-labelledby="title"></dialog>`;
  const go = root.getElementById('go'), dialog = root.querySelector('dialog');
  const make = (tag, props = {}, ...children) => { const e = Object.assign(document.createElement(tag), props); e.append(...children); return e; };

  const LABEL = '匯入志願序';
  let timer, press;
  /** Says something on the button: for a while, or until the next word if pressing it does something. */
  function tell(text, action) {
    clearTimeout(timer);
    go.textContent = text;
    press = action;
    if (!action) timer = setTimeout(tell, 8000, LABEL, ask);
  }

  function show(title, about, note, ...rest) {
    const heading = make('h2', {id: 'title', tabIndex: -1, textContent: title});
    dialog.replaceChildren(make('header', {}, heading, make('p', {textContent: about})), ...(note ? [make('p', {className: 'note', textContent: note})] : []), ...rest);
    if (!dialog.open) dialog.showModal();
    // Not on a button, so that a key pressed too early does not send anything.
    heading.focus();
  }
  const line = (no, c, said, kind = '') => make('li', {className: kind}, make('i', {textContent: no}), make('div', {}, make('b', {textContent: c.name || c.code}), make('small', {textContent: c.name ? c.code : ''})), make('span', {textContent: said}));
  const button = (text, action, main) => make('button', {type: 'button', className: main ? 'main' : '', textContent: text, onclick: () => { dialog.close(); action?.(); }});
  const foot = (text, ...buttons) => make('footer', {}, ...(text ? [make('p', {textContent: text})] : []), make('div', {className: 'acts'}, ...buttons));

  /** The order as it will be. Nothing has been sent yet. */
  function preview(list, note) {
    // An empty list may have no table to sort yet.
    try { saver(); } catch { if (rows().length || !document.getElementById('SingleAdd')) return tell(BROKEN); }
    const {now, was, add, over, extra} = compare(list), start = todo => () => {
      const job = {stage: 'add', list, todo, total: todo.length, added: 0, refused: []};
      addNext(job);
    };
    const names = new Map(now.map(r => [r.code, r.name])), coming = [...list.filter(c => !over.includes(c)), ...extra];
    const lines = coming.map((c, i) => {
      const from = was.get(c.code), named = {code: c.code, name: names.get(c.code) || c.name};
      return add.includes(c) ? line(i + 1, named, '還沒登記', 'new') : extra.includes(c) ? line(i + 1, named, '課程查詢裡沒有，排在最後') : from === i + 1 ? line(i + 1, named, '不變') : line(i + 1, named, `原本 ${from}`, 'move');
    });
    const settled = same(target(list), now.map(r => r.code)), here = now.length > 0;
    show('匯入志願序', `從課程查詢複製的 ${list.length} 個志願${extra.length ? `，加上學校這裡原有的 ${extra.length} 個` : ''}`, note,
      make('ol', {}, ...lines, ...over.map(c => line('–', c, `學校只收 ${MOST} 個志願`, 'out'))),
      !add.length && settled ? foot('學校這裡的順序已經一樣，不用更動。', button('關閉'))
        : foot(`按下後會直接存到學校的系統，和自己動手一樣，而且不會取消任何志願。${add.length > 1 ? `加入時一次一門，每門間隔 ${PAUSE / 1000} 秒，請先不要關閉這一頁。` : ''}`,
          ...(add.length ? [button(`加入 ${add.length} 門，再排好順序`, start(add), true)] : []),
          ...(here && !settled ? [button(add.length ? '只排已經登記的' : '照這個順序存好', start([]), !add.length)] : []), button('取消')));
  }

  function result({refused}) {
    show(`有 ${refused.length} 門沒有加入`, `其他 ${rows().length} 個志願已經排好，學校也存好了。`, '',
      make('ol', {}, ...refused.map(c => line('–', c, c.why || '學校沒有收下', 'out'))), foot('', button('關閉', () => tell(LABEL, ask), true)));
  }

  function take(text) {
    const head = HEAD.exec(text), here = semester();
    const list = head ? text.slice(head[0].length).split('\n').map(l => l.trim().split('\t')).filter(([code]) => CODE.test(code)).map(([code, name = '']) => ({code, name})) : [];
    const once = list.filter((c, i) => list.findIndex(o => o.code === c.code) === i);
    dialog.close();
    if (!once.length) return tell('剪貼簿裡沒有志願序。請先在課程查詢的「登記志願」按「複製志願序」');
    if (head[1] && here && head[1] !== here) return tell(`沒有匯入：那是 ${head[1]} 學期的志願序，這裡是 ${here} 學期`);
    preview(once);
  }
  async function ask() {
    let text;
    try { text = await navigator.clipboard.readText(); } catch {
      const box = make('textarea', {ariaLabel: '志願序', placeholder: '在這裡按 Ctrl+V'});
      box.addEventListener('input', () => take(box.value));
      show('貼上志願序', '先在課程查詢的「登記志願」按「複製志願序」，再貼到這裡。', '', box, foot('', button('取消')));
      box.focus();
      return;
    }
    take(text);
  }

  go.addEventListener('click', () => (press ?? ask)());
  addEventListener('paste', e => {
    const text = e.clipboardData?.getData('text') ?? '';
    if (HEAD.test(text) && !e.target.closest?.('input,textarea') && !dialog.open && !kept()) { e.preventDefault(); take(text); }
  });
  tell(LABEL, ask);
  document.body.append(host);
  const job = kept();
  // The page makes its rows draggable when it is ready, which may be a moment after this.
  if (job) window.jQuery(() => setTimeout(resume, 50, job));
}
