# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Students at NTUST (臺科大, Taiwan Tech), who read Traditional Chinese. They use it in the weeks around 初選 and 加退選, mostly on a laptop with the school's course selection system open in another window, and sometimes on a phone. Many meet it for the first time through its GitHub release.

The job: find courses that fit into the week they already have, and decide which ones to register for and in what order, knowing that popular courses are drawn by lot.

A second user is software: AI agents and scripts use the same planner through a local API and a command line. Agents have a ranking of their own to work on. The student sees it beside theirs and decides what to pull from it.

## Product Purpose

It searches one semester's courses, arranges a timetable, and orders the 志願 (ranked choices). It has worked when a student leaves with a list and an order that they can enter in the school's system without surprises: no unnoticed clashes, no full courses, and a backup for what may not be drawn.

## Positioning

Every course is shown against the student's own week. Empty periods are painted on the timetable to find what fits them, and courses at the same time are held as ranked backups instead of being refused as clashes. Credits count only what can really be taken.

## Operating Context

- A small program runs on the student's own computer and shows the page in a window of its own, made with [mygo](https://github.com/egoist/mygo) from the system's web view. The same page opens in a browser, and works as a single file without the program.
- Work goes back and forth between searching and the timetable, often dozens of times in one sitting.
- Lists come in from two pages of the school's system, 選課清單 and 初選登記選課, by a Firefox plugin, by pasting, or from a saved page.
- The ranking goes back to 初選登記選課 by the same plugin. The student sees the new order on the school's page and agrees before anything is sent. It uses the page's own steps, adds one course at a time, and never takes one off.
- Syllabi open on the school's own page. Past grades come from myNTUST with the student's own token.
- About 2,000 courses in a semester; one search can show from none to all of them.

## Capabilities and Constraints

- Not official, and the planner does not register anyone for a course. The page says so. Only the plugin can, on the school's own page, when the student presses its button and confirms.
- Seat numbers are as old as the last download, which the page states. They are not live.
- Requests to the school are few and slow on purpose. The page must not cause more of them.
- Terms are the school's: 學分, 必修, 選修, 通識向度 (A to F), 志願, 衝堂, 加退選, 初選, 節次 0 to 10 and A to D.
- The page is built into one HTML file with Solid and TypeScript, and the Go program embeds it. It must also work offline.
- Light and dark follow the system.

## Evidence on Hand

- Real course data for the semester in the program's cache.
- Screenshots in `assets/` that use a made-up timetable.
- There are no testimonials, user counts or endorsements, and none may be invented.

## Product Principles

1. The student's week is the reference for everything else on the page.
2. Say what stands in the way, and what to do about it, before the student commits.
3. Nothing is lost: every change to the timetable can be undone.
4. Be plain about what the numbers are, how old they are, and where they come from.
5. The school's system has the last word.

## Accessibility & Inclusion

Everything works with a keyboard and a screen reader, including painting periods and reordering choices. Colour is never the only sign of a state. Movement stays off for those who ask for less of it.
