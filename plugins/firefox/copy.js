/* Adds a button to the school's 選課清單 and 初選登記選課 pages that copies course codes for course-query to
   paste. Only the codes and the semester are copied, and nothing is sent anywhere. */
const CODE = /^[0-9A-Z]{2}[0-9G][0-9A-Z]{4}[0-9]{2}$/;
const ranking = location.pathname.startsWith('/First/');
const label = ranking ? '複製志願序' : '複製選課清單';

/* Read when the button is pressed, because the ranking can be dragged into another order. */
function codes() {
  const heading = ranking ? '志願序' : '課碼';
  const tables = [...document.querySelectorAll('table')].map(t => [...t.rows].flatMap(r => [...r.cells]).map(c => c.textContent.trim()));
  return [...new Set(tables.filter(cells => cells.includes(heading)).flat().filter(text => CODE.test(text)))];
}

/* Every page links to both 選課清單 and 選課清單(1152), so the number belongs only to the page behind that link.
   初選 is for the same coming semester. frontend/src/import.ts has the same rule for saved pages. */
function semester() {
  const number = a => /[(（](\d{3}[12H])[)）]/.exec(a?.textContent)?.[1];
  const links = [...document.querySelectorAll('a[href*="/ChooseList/"]')];
  return number(ranking ? links.find(number) : links.find(a => a.pathname === location.pathname));
}

const button = document.createElement('button');
button.type = 'button';
button.textContent = label;
button.style.cssText = 'position:fixed;right:20px;bottom:20px;z-index:1000;padding:10px 18px;border:2px solid #fff;border-radius:8px;background:#26348b;color:#fff;font:bold 16px/1.4 sans-serif;box-shadow:0 2px 10px rgba(0,0,0,.35);cursor:pointer';
let timer;
button.addEventListener('click', async () => {
  const list = codes(), term = semester();
  let said = '這一頁沒有課號';
  if (list.length) {
    try {
      await navigator.clipboard.writeText([`臺科大${ranking ? '志願序' : '選課清單'}${term ? ` ${term}` : ''}`, ...list].join('\n') + '\n');
      said = `已複製 ${list.length} 門，到課程查詢按 Ctrl+V`;
    } catch { said = '瀏覽器不允許複製'; }
  }
  button.textContent = said;
  clearTimeout(timer);
  timer = setTimeout(() => button.textContent = label, 5000);
});
document.body.append(button);
