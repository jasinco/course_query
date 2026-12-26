---
name: 臺科大課程查詢
description: Courses on sage, the week on moss, after a stoneware matcha set
colors:
  moss: "#2f342c"
  sage: "#b4b8a9"
  night: "#1c1f19"
  ink: "#10120e"
  soft-on-sage: "#3a3e35"
  soft-on-moss: "#b9b8a8"
  stone: "#b1b09e"
  matcha: "#b5c77a"
  tried: "#ffffff"
  ember: "#ec6b51"
  seal-red: "#7c1c10"
  glaze-ink: "#151712"
typography:
  display:
    fontFamily: "Inter, PingFang TC, Microsoft JhengHei, Noto Sans TC, sans-serif"
    fontSize: "108px"
    fontWeight: 800
    lineHeight: 0.74
    letterSpacing: "-0.06em"
  headline:
    fontSize: "34px"
    fontWeight: 800
    lineHeight: 1.12
    letterSpacing: "-0.035em"
  title:
    fontSize: "17px"
    fontWeight: 700
    lineHeight: 1.4
    letterSpacing: "-0.01em"
  body:
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Azeret Mono, PingFang TC, Microsoft JhengHei, Noto Sans TC, monospace"
    fontSize: "12px"
    fontWeight: 400
    lineHeight: 1.5
    letterSpacing: "-0.02em"
  seal:
    fontFamily: "Kaisei Tokumin, Songti TC, PMingLiU, Noto Serif TC, serif"
    fontSize: "27px"
    fontWeight: 700
    lineHeight: 1
rounded:
  tile: "4px"
  course: "6px"
  control: "10px"
spacing:
  grout: "3px"
  sm: "8px"
  md: "16px"
  lg: "32px"
components:
  button:
    backgroundColor: "#cbcdc3"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0 14px"
    height: "38px"
  button-solid:
    backgroundColor: "{colors.moss}"
    textColor: "#ffffff"
    rounded: "{rounded.control}"
    padding: "0 20px"
    height: "44px"
  button-solid-on-moss:
    backgroundColor: "{colors.stone}"
    textColor: "{colors.ink}"
    rounded: "{rounded.control}"
    padding: "0 14px"
    height: "38px"
  course-settled:
    backgroundColor: "{colors.matcha}"
    textColor: "{colors.glaze-ink}"
    rounded: "{rounded.course}"
    padding: "7px 9px"
  course-tried:
    backgroundColor: "{colors.tried}"
    textColor: "{colors.glaze-ink}"
    rounded: "{rounded.course}"
    padding: "7px 9px"
---

# Design System: 臺科大課程查詢

## Overview

**Creative North Star: "The Tea Set"**

The page follows the look of chawanset.com, a stoneware matcha set: the user chose it. One screen is split from top to bottom into two flat fields. Courses are looked for on pale sage, and the student's week lies on dark moss. Colour is kept for the courses themselves, so a few glazed blocks are the brightest things on the page.

Only the palette, the type and the split are taken from that site. Its name, logo, pictures and wording are not.

**Key Characteristics:**
- Two flat fields with a straight edge between them
- Two very large figures: the credit total and the number of results
- Hairlines between rows, and no cards
- Serif characters in small seals

## Colors

Clay and tea: two greens near grey, one bright green, and white.

### Primary
- **Moss** (#2f342c): the week, the heads of dialogs, and filled buttons on sage.
- **Sage** (#b4b8a9): the search side and dialogs. In dark mode it becomes **Night** (#1c1f19), and moss stays as it is.

### Secondary
- **Matcha** (#b5c77a): a settled course, and whatever is on or done: the switch, the tick, the message at the bottom. Settled courses take one of three close greens so that neighbours can be told apart.
- **White** (#ffffff): what is being tried. A chosen period, and the course under the pointer.
- **Ember** (#ec6b51): a clash, on moss. On sage, clashes and full courses are written in **Seal Red** (#7c1c10).

### Tertiary
- **Pottery Glazes** (`oklch(.775 .062 hue)`): one for each ranked course. The hues are `HUES` in `frontend/src/plan.ts`.

### Neutral
- **Ink** (#10120e) on sage and white on moss: text.
- **Soft** (#3a3e35 on sage, #b9b8a8 on moss): second lines and labels.
- **Stone** (#b1b09e): the filled button on moss.
- Hairlines are ink or white at 17 to 28%. Controls at rest are white at 30% on sage and at 8% on moss.

### Named Rules
**The One Job Rule.** Matcha, white blocks and ember never appear as decoration. If a block is white, the student is trying it.

**The Quiet Clay Rule.** Everything that is not a course stays near grey. A new colour needs a meaning first.

## Typography

**Sans:** Inter, whose display cut comes in at large sizes, with the system's Chinese face. **Mono:** Azeret Mono for codes, times and counts. **Seal:** Kaisei Tokumin, of which only 課, 表 and the days of the week are built in.

### Hierarchy
- **Display** (800, 108px, tight): the credit total. The number of results is 64px in the same cut.
- **Headline** (800, 34px, 1.12): dialog titles. Sections of the week are 24px.
- **Title** (700, 17px, 1.4): course names.
- **Body** (400, 15px, 1.5): text. Prose stays under 65 characters a line.
- **Label** (400, 12px, mono): codes, times, seats, the age of the data.
- **Seal** (700, 27px): the two characters beside the total, and the days at 18px.

**The Two Figures Rule.** Only the credit total and the number of results are ever set very large.

## Layout

- From 1040px: sage on the left, moss on the right at 41% between 480 and 820px. The 72px bar crosses both and takes the colour under it. Each side scrolls by itself.
- From 1280px the filters stand in a 184px rail beside the results. Below that they wrap above them, and on a phone they slide sideways.
- Under 1040px there are two views, switched at the bottom edge. Searching is all sage and the week is all moss.
- The side margin is 32px, or 16px on a phone.
- Periods are 28 to 40px high, depending on the window, with 3px of grout.
- Fingers get targets of at least 44px.

## Elevation & Depth

Flat. The two fields differ in tone, and rows are divided by hairlines. Only four things cast a shadow, because they really are in front: a dialog, an open picker, the message at the bottom, and a wish that is being dragged.

## Shapes

Fields and rows are square. Small things are slightly rounded, like a tile edge: 4px for a period, 6px for a course, 10px for controls and dialogs. The mark at the top is the only circle.

## Components

### Buttons
- **Quiet** (38px): a lighter patch of the field it stands on.
- **Solid** (44px): moss on sage, stone on moss. One at a time.
- **Words** (移除, 清空, 大綱): plain text that is underlined under the pointer.
- **Add** (44px square): moss when its row is pointed at, and moss with a matcha tick once the course is in the timetable.

### Filters
- A picker's button stands on a hairline, and is filled with moss when it differs from the usual choice. Sorting is not a filter, so its button never is. Checkboxes are empty squares until they are ticked.

### Picker
- Every drop-down of the page is one (`Choose.tsx`), and there is no plain `<select>`. In use, the button's arrow becomes a cross that clears it.
- The panel is moss, stands in front of the sage and shows everything at once: departments in up to three columns, grouped by kind, with the code before the name and the number of courses after it. The choice in force is matcha.
- Departments can be typed by name, short name or code.
- Several dimensions can be on at once. Each has a tick box, its letter works as a key, and the panel stays open until the button at its foot, which says how many courses there are.
- A click beside the panel only closes it.
- Choices of the other level come last, under a line that says that picking one changes the level.
- On a phone the panel comes up from the bottom edge, and the keyboard waits until the search box is touched.

### Result
- A row between hairlines: the name, two lines of facts, the seats with a thin bar, the syllabus and the comment as words, one above the other, and the add button. No picture: the week on the right shows where the course goes.

### Comment
- The user's own words stand on a slip of the lighter shade (`--field`), with a small speech bubble, under the facts of a course. A click turns the slip into the box to write in, in the same place and size.
- Everything typed is kept at once, so there is no save button. Enter or a click elsewhere ends it.
- On the timetable a small solid bubble in the corner of the block says that there is one.

### Timetable
- Bare tiles are 7.5% white, or 4% in the evening. A course covers its tiles and the grout between them. Backups are narrow numbered strips beside the course they stand in for.
- Pointing at a result lays it on the week in white, or ember if it clashes, and the other courses step back.
- An added course lands in white and then takes its glaze.

### Header of the week
- The seal 課表, the total, what it counts, and the actions. Below it is a thin bar for each course that counts, as wide as its credits.

## Do's and Don'ts

### Do:
- **Do** set dark ink (#151712) on every glaze.
- **Do** use the same glaze for a course in the timetable, the bar and the list.
- **Do** say in words what a colour says: 衝堂, 已滿, 志願 1.
- **Do** keep motion at 0.6s or less, for a change of state only, and off for those who ask for less.

### Don't:
- **Don't** draw grid lines or white cells in the empty timetable. The user asked for it not to look like Excel.
- **Don't** put a small map or picture in the results. The user had it removed.
- **Don't** give a wish a hue near matcha (about 118) or ember (about 33).
- **Don't** add cards, a third field, or gradients.
- **Don't** load fonts or anything else from other sites. The page works offline.
